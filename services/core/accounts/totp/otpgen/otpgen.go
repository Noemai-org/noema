// Package otpgen is the approved library's side of the second factor (R42; the Founder approved github.com/pquerna/otp on 2 Jan 2027). It only computes the code of a secret at a
// counter, with the digits and the algorithm the Founder chose. The period, the skew and the single use of a code are totp's, not the library's.
package otpgen

import (
	"errors"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/hotp"
)

// Generator implements totp.Generator.
type Generator struct{ opts hotp.ValidateOpts }

// New refuses unset digits and any algorithm other than SHA-1, SHA-256 and SHA-512. Both are Founder values with no default.
func New(d otp.Digits, a otp.Algorithm) (Generator, error) {
	if d != otp.DigitsSix && d != otp.DigitsEight {
		return Generator{}, errors.New("otpgen: the digits are a Founder value with no default (6 or 8)")
	}
	if a != otp.AlgorithmSHA1 && a != otp.AlgorithmSHA256 && a != otp.AlgorithmSHA512 {
		return Generator{}, errors.New("otpgen: the algorithm is a Founder value with no default (SHA-1, SHA-256 or SHA-512)")
	}
	return Generator{opts: hotp.ValidateOpts{Digits: d, Algorithm: a}}, nil
}

// Code is the code for a base32 secret at a counter.
func (g Generator) Code(secret string, counter uint64) (string, error) {
	return hotp.GenerateCodeCustom(secret, counter, g.opts)
}
