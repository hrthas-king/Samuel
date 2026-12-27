package portfolio

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

var (
	ratZero = big.NewRat(0, 1)
	ratOne  = big.NewRat(1, 1)
	rat100  = big.NewRat(100, 1)
)

// ParseDecimal parses a strict base-10 decimal string (no fractions or Inf/NaN).
// Optional thousands separators (',') are stripped only when surrounded by digits.
func ParseDecimal(raw string) (*big.Rat, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, fmt.Errorf("数值不能为空")
	}
	// Accept unicode minus sign (−) as ASCII '-'
	s = strings.ReplaceAll(s, "−", "-")
	s = strings.ReplaceAll(s, ",", "")
	if strings.ContainsAny(s, "/eE") {
		return nil, fmt.Errorf("无效的十进制数值: %q", raw)
	}
	check := s
	if check[0] == '+' || check[0] == '-' {
		check = check[1:]
	}
	if check == "" || check == "." {
		return nil, fmt.Errorf("无效的十进制数值: %q", raw)
	}
	dots := 0
	digits := 0
	for i := 0; i < len(check); i++ {
		c := check[i]
		if c == '.' {
			dots++
			if dots > 1 {
				return nil, fmt.Errorf("无效的十进制数值: %q", raw)
			}
			continue
		}
		if c < '0' || c > '9' {
			return nil, fmt.Errorf("无效的十进制数值: %q", raw)
		}
		digits++
	}
	if digits == 0 {
		return nil, fmt.Errorf("无效的十进制数值: %q", raw)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, fmt.Errorf("无效的十进制数值: %q", raw)
	}
	return r, nil
}

// RatFromFloat converts a finite float64 using its shortest decimal representation.
func RatFromFloat(v float64) (*big.Rat, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, fmt.Errorf("非有限数值")
	}
	return ParseDecimal(strconv.FormatFloat(v, 'f', -1, 64))
}

func cloneRat(r *big.Rat) *big.Rat {
	if r == nil {
		return nil
	}
	return new(big.Rat).Set(r)
}

func zeroRat() *big.Rat {
	return new(big.Rat)
}

func pow10Int(scale int) *big.Int {
	if scale <= 0 {
		return big.NewInt(1)
	}
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
}

// RoundHalfUp rounds r to `scale` decimal places, half away from zero.
func RoundHalfUp(r *big.Rat, scale int) *big.Rat {
	if r == nil {
		return nil
	}
	if scale < 0 {
		scale = 0
	}
	factor := pow10Int(scale)
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(factor))
	num := new(big.Int).Set(scaled.Num())
	den := scaled.Denom()
	neg := num.Sign() < 0
	if neg {
		num.Neg(num)
	}
	quo, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	doubledRem := new(big.Int).Lsh(rem, 1)
	if doubledRem.Cmp(den) >= 0 {
		quo.Add(quo, big.NewInt(1))
	}
	if neg && quo.Sign() > 0 {
		quo.Neg(quo)
	}
	return new(big.Rat).SetFrac(quo, factor)
}

// FormatFixed formats r rounded half-away-from-zero to exactly `scale` decimal places.
func FormatFixed(r *big.Rat, scale int) string {
	if r == nil {
		return ""
	}
	rounded := RoundHalfUp(r, scale)
	return rounded.FloatString(scale)
}

// FormatPlain formats r rounded to up to `maxScale` decimal places without trailing fractional zeros.
func FormatPlain(r *big.Rat, maxScale int) string {
	if r == nil {
		return ""
	}
	s := FormatFixed(r, maxScale)
	if maxScale > 0 && strings.ContainsRune(s, '.') {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	if s == "-0" {
		return "0"
	}
	return s
}

func RatFloat(r *big.Rat) float64 {
	if r == nil {
		return 0
	}
	f, _ := r.Float64()
	return f
}

func RatFloatRounded(r *big.Rat, scale int) float64 {
	if r == nil {
		return 0
	}
	f, _ := RoundHalfUp(r, scale).Float64()
	return f
}
