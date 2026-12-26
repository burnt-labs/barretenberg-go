package barretenberg

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func loadStatic(tb testing.TB, name string) []byte {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "statics", name))
	if err != nil {
		tb.Fatal(err)
	}
	return data
}

// withHeader returns a copy of vkey with one of its three header fields (log
// circuit size, public input count, public input offset) replaced.
func withHeader(vkey []byte, field int, value uint64) []byte {
	out := bytes.Clone(vkey)
	binary.BigEndian.PutUint64(out[(field+1)*FieldElementSize-8:], value)
	return out
}

func TestVKeySizeIsExact(t *testing.T) {
	vkey := loadStatic(t, "vk")
	if len(vkey) != VKeySizeBytes {
		t.Fatalf("test key has %d bytes, VKeySizeBytes is %d", len(vkey), VKeySizeBytes)
	}
	long := append(bytes.Clone(vkey), vkey...)
	for n := 0; n <= len(long); n++ {
		key, err := ParseVerificationKey(long[:n])
		if n == VKeySizeBytes {
			if err != nil {
				t.Fatalf("intact key: %v", err)
			}
			key.Close()
			continue
		}
		if !errors.Is(err, ErrInvalidVKey) {
			t.Fatalf("%d bytes: got %v, want ErrInvalidVKey", n, err)
		}
		if n > 0 && !errors.Is(ValidateVerificationKeyBytes(long[:n], 0), ErrInvalidVKey) {
			t.Fatalf("%d bytes passed ValidateVerificationKeyBytes", n)
		}
	}
}

// The native library checks the header, and its reason reaches the caller.
func TestVKeyHeaderBounds(t *testing.T) {
	vkey := loadStatic(t, "vk")
	for name, tc := range map[string]struct {
		field  int
		value  uint64
		reason string
	}{
		"log size zero":            {0, 0, "invalid circuit size"},
		"log size too large":       {0, 26, "invalid circuit size"},
		"log size beyond a shift":  {0, 64, "invalid circuit size"},
		"too many public inputs":   {1, 1 << 25, "more public inputs"},
		"public input count wraps": {1, 1<<64 - 1, "more public inputs"},
		"offset outside circuit":   {2, 1<<25 + 1, "more public inputs"},
		"offset wraps":             {2, 1<<64 - 1, "more public inputs"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseVerificationKey(withHeader(vkey, tc.field, tc.value))
			if !errors.Is(err, ErrInvalidVKey) || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("got %v, want ErrInvalidVKey with %q", err, tc.reason)
			}
		})
	}
}

func TestVKeyHeaderHighBits(t *testing.T) {
	vkey := loadStatic(t, "vk")
	for field := range 3 {
		for i := range FieldElementSize - 8 {
			key := bytes.Clone(vkey)
			key[field*FieldElementSize+i] = 1
			if _, err := ParseVerificationKey(key); !errors.Is(err, ErrInvalidVKey) || !strings.Contains(err.Error(), "exceeds 64 bits") {
				t.Fatalf("field %d byte %d: got %v", field, i, err)
			}
		}
	}
}

func TestProofAndInputLengths(t *testing.T) {
	vkey, err := ParseVerificationKey(loadStatic(t, "vk"))
	if err != nil {
		t.Fatal(err)
	}
	defer vkey.Close()
	proof, inputs := loadStatic(t, "proof"), loadStatic(t, "public_inputs")
	count := len(inputs) / FieldElementSize

	if _, err := ParseProof(proof[:len(proof)-1]); !errors.Is(err, ErrInvalidProof) {
		t.Errorf("ParseProof: got %v, want ErrInvalidProof", err)
	}
	for name, tc := range map[string]struct {
		proof, inputs []byte
		count         int
		want          error
	}{
		"intact":                  {proof, inputs, count, nil},
		"no proof":                {nil, inputs, count, ErrInvalidProof},
		"partial proof element":   {proof[:len(proof)-1], inputs, count, ErrInvalidProof},
		"partial input":           {proof, inputs[:len(inputs)-1], count, ErrInvalidPublicInputs},
		"more inputs than count":  {proof, inputs, 0, ErrInvalidPublicInputs},
		"fewer inputs than count": {proof, inputs, count + 1, ErrInvalidPublicInputs},
		"negative count":          {proof, inputs, -1, ErrInvalidPublicInputs},
	} {
		if err := vkey.handle.verifyProof(tc.proof, tc.inputs, tc.count); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
	}
}

// Errors keep their own reason when many goroutines fail at once.
func TestErrorDetailUnderConcurrency(t *testing.T) {
	vkey := loadStatic(t, "vk")
	cases := map[string][]byte{
		"invalid circuit size": withHeader(vkey, 0, 0),
		"more public inputs":   withHeader(vkey, 1, 1<<25),
	}
	var wg sync.WaitGroup
	for reason, key := range cases {
		for range 16 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 200 {
					if _, err := ParseVerificationKey(key); err == nil || !strings.Contains(err.Error(), reason) {
						t.Errorf("got %v, want %q", err, reason)
						return
					}
				}
			}()
		}
	}
	wg.Wait()
}

// overlay writes patch over a copy of data. Fuzzing random bytes would almost
// never get past the length check; fuzzing a patch always does.
func overlay(data, patch []byte, offset uint16) []byte {
	out := bytes.Clone(data)
	copy(out[int(offset)%len(out):], patch)
	return out
}

// FuzzParseVerificationKey looks for keys that crash the native library, or
// that it accepts although their size or header makes no sense.
func FuzzParseVerificationKey(f *testing.F) {
	vkey := loadStatic(f, "vk")
	f.Add(vkey, uint16(0))
	f.Add(vkey[:1024], uint16(0))
	f.Add(append(bytes.Clone(vkey), 0), uint16(0))
	f.Add(make([]byte, VKeySizeBytes), uint16(0))
	f.Add([]byte{26}, uint16(31))
	f.Add(bytes.Repeat([]byte{0xFF}, 8), uint16(56))
	f.Add(make([]byte, 4*FieldElementSize), uint16(3*FieldElementSize))
	f.Fuzz(func(t *testing.T, data []byte, offset uint16) {
		for _, candidate := range [][]byte{data, overlay(vkey, data, offset)} {
			key, err := ParseVerificationKey(candidate)
			if err != nil {
				if !errors.Is(err, ErrInvalidVKey) {
					t.Fatalf("unexpected error: %v", err)
				}
				continue
			}
			size, sizeErr := key.CircuitSize()
			inputs, inputsErr := key.NumPublicInputs()
			key.Close()
			if len(candidate) != VKeySizeBytes || sizeErr != nil || size < 2 || size > 1<<25 || inputsErr != nil || uint64(inputs) > size {
				t.Fatalf("accepted %d bytes, circuit size %d (%v), %d public inputs (%v)", len(candidate), size, sizeErr, inputs, inputsErr)
			}
		}
	})
}

// FuzzParseProof checks that a parsed proof is whole elements and unchanged.
func FuzzParseProof(f *testing.F) {
	proof := loadStatic(f, "proof")
	f.Add(proof)
	f.Add(proof[:len(proof)-1])
	f.Add(proof[:FieldElementSize])
	f.Fuzz(func(t *testing.T, data []byte) {
		parsed, err := ParseProof(data)
		if err != nil {
			if !errors.Is(err, ErrInvalidProof) {
				t.Fatalf("unexpected error: %v", err)
			}
			return
		}
		if len(data)%FieldElementSize != 0 || !bytes.Equal(parsed.Bytes(), data) {
			t.Fatalf("accepted %d bytes", len(data))
		}
	})
}

// FuzzVerifyWithBytes looks for proofs, public inputs and keys that crash the
// native library or get two different answers, and for a changed proof or
// public input of the same length that still verifies.
func FuzzVerifyWithBytes(f *testing.F) {
	vkey, proof, inputs := loadStatic(f, "vk"), loadStatic(f, "proof"), loadStatic(f, "public_inputs")
	size := uint16(len(proof))
	f.Add([]byte{}, uint16(0), []byte{}, uint16(0), size, inputs)
	f.Add([]byte{}, uint16(0), make([]byte, FieldElementSize), uint16(0), size, inputs)
	f.Add([]byte{}, uint16(0), []byte{}, uint16(0), size-FieldElementSize, inputs)
	f.Add([]byte{}, uint16(0), []byte{}, uint16(0), size+FieldElementSize, inputs)
	f.Add([]byte{}, uint16(0), []byte{}, uint16(0), size, []byte{})
	f.Add([]byte{25}, uint16(31), []byte{}, uint16(0), size, inputs)
	f.Add(make([]byte, 4*FieldElementSize), uint16(3*FieldElementSize), []byte{}, uint16(0), size, inputs)
	long := append(bytes.Clone(proof), proof...)
	f.Fuzz(func(t *testing.T, vkeyPatch []byte, vkeyOffset uint16, proofPatch []byte, proofOffset, proofSize uint16, inputData []byte) {
		vkeyData := overlay(vkey, vkeyPatch, vkeyOffset)
		key, err := ParseVerificationKey(vkeyData)
		if err != nil {
			return
		}
		verifier, err := NewVerifier(key)
		if err != nil {
			t.Fatal(err)
		}
		defer verifier.Close()

		elements := int(proofSize) / FieldElementSize
		proofData := overlay(long, proofPatch, proofOffset)[:min(elements*FieldElementSize, len(long))]
		parsed, err := ParseProof(proofData)
		if err != nil {
			return
		}
		inputData = inputData[:len(inputData)/FieldElementSize*FieldElementSize]
		var elems [][]byte
		for i := 0; i < len(inputData); i += FieldElementSize {
			elems = append(elems, inputData[i:i+FieldElementSize])
		}

		first, firstErr := verifier.VerifyWithBytes(parsed, elems)
		second, secondErr := verifier.VerifyWithBytes(parsed, elems)
		if first != second || (firstErr == nil) != (secondErr == nil) {
			t.Fatalf("two answers for the same input: %v (%v) and %v (%v)", first, firstErr, second, secondErr)
		}
		intact := bytes.Equal(proofData, proof) && bytes.Equal(inputData, inputs)
		sameLength := len(proofData) == len(proof) && len(inputData) == len(inputs)
		if first && !intact && sameLength && bytes.Equal(vkeyData, vkey) && canonical(proofData) && canonical(inputData) {
			t.Fatal("a changed proof or public input of the same length verified")
		}
	})
}

// scalarModulus is the order of the BN254 scalar field.
var scalarModulus, _ = hex.DecodeString("30644e72e131a029b85045b68181585d2833e84879b9709143e1f593f0000001")

// canonical reports whether every element is below the BN254 scalar modulus.
// The native library reduces the others, so they are second encodings of a value.
func canonical(data []byte) bool {
	for i := 0; i+FieldElementSize <= len(data); i += FieldElementSize {
		if bytes.Compare(data[i:i+FieldElementSize], scalarModulus) >= 0 {
			return false
		}
	}
	return true
}
