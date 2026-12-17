package instance

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

const (
	// InstanceIDLength is the length of short instance IDs.
	InstanceIDLength = 16
	// instanceIDAlphabet is lowercase to avoid aliases on case-insensitive
	// filesystems such as Windows.
	instanceIDAlphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
)

// NewInstanceID returns a fresh instance ID: either a lowercase 16-character
// alphanumeric ID or a UUID v4, matching the previous backend.
func NewInstanceID(useShort bool) (string, error) {
	if !useShort {
		bytes := make([]byte, 16)
		if _, err := rand.Read(bytes); err != nil {
			return "", fmt.Errorf("generate UUID: %w", err)
		}
		bytes[6] = (bytes[6] & 0x0f) | 0x40
		bytes[8] = (bytes[8] & 0x3f) | 0x80
		encoded := hex.EncodeToString(bytes)
		return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32], nil
	}

	result := make([]byte, InstanceIDLength)
	buffer := make([]byte, 1)
	for i := range result {
		// Rejection sampling keeps every alphabet character equally likely.
		const limit = byte(256 - (256 % len(instanceIDAlphabet)))
		for {
			if _, err := rand.Read(buffer); err != nil {
				return "", fmt.Errorf("generate instance id: %w", err)
			}
			if buffer[0] < limit {
				result[i] = instanceIDAlphabet[int(buffer[0])%len(instanceIDAlphabet)]
				break
			}
		}
	}
	return string(result), nil
}
