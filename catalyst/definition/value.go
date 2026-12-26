package definition

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

type ValueType string

const (
	Int8    ValueType = "int8"
	Uint8   ValueType = "uint8"
	Int16   ValueType = "int16"
	Uint16  ValueType = "uint16"
	Int32   ValueType = "int32"
	Uint32  ValueType = "uint32"
	Int64   ValueType = "int64"
	Uint64  ValueType = "uint64"
	Float32 ValueType = "float32"
	Float64 ValueType = "float64"
)

const largestExactInteger = 1 << 53

type integerRange struct {
	minimum float64
	maximum float64
}

var integerRanges = map[ValueType]integerRange{
	Int8:   {math.MinInt8, math.MaxInt8},
	Uint8:  {0, math.MaxUint8},
	Int16:  {math.MinInt16, math.MaxInt16},
	Uint16: {0, math.MaxUint16},
	Int32:  {math.MinInt32, math.MaxInt32},
	Uint32: {0, math.MaxUint32},
	Int64:  {-largestExactInteger, largestExactInteger},
	Uint64: {0, largestExactInteger},
}

func (valueType ValueType) Size() int {
	switch valueType {
	case Int8, Uint8:
		return 1
	case Int16, Uint16:
		return 2
	case Int32, Uint32, Float32:
		return 4
	case Int64, Uint64, Float64:
		return 8
	default:
		return 0
	}
}

func (value Value) Encode(number float64) ([]byte, error) {
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return nil, errors.New("value is not a finite number")
	}

	if value.Minimum != nil && number < *value.Minimum {
		return nil, fmt.Errorf("the value must be at least %v", *value.Minimum)
	}

	if value.Maximum != nil && number > *value.Maximum {
		return nil, fmt.Errorf("the value must be at most %v", *value.Maximum)
	}

	encoded := make([]byte, 8)
	switch value.Type {
	case Float32:
		if math.Abs(number) > math.MaxFloat32 {
			return nil, fmt.Errorf("value %v does not fit into float32", number)
		}

		binary.LittleEndian.PutUint32(encoded, math.Float32bits(float32(number)))
	case Float64:
		binary.LittleEndian.PutUint64(encoded, math.Float64bits(number))
	default:
		limits, ok := integerRanges[value.Type]
		if !ok {
			return nil, fmt.Errorf("unknown value type %q", value.Type)
		}

		if number != math.Trunc(number) || number < limits.minimum || number > limits.maximum {
			return nil, fmt.Errorf("value %v does not fit into %s", number, value.Type)
		}

		binary.LittleEndian.PutUint64(encoded, uint64(int64(number)))
	}

	return encoded[:value.Type.Size()], nil
}

func (valueType ValueType) Clamp(number float64) float64 {
	limits, ok := integerRanges[valueType]
	switch {
	case ok:
		return math.Trunc(min(max(number, limits.minimum), limits.maximum))
	case valueType == Float32:
		return min(max(number, -math.MaxFloat32), math.MaxFloat32)
	default:
		return min(max(number, -math.MaxFloat64), math.MaxFloat64)
	}
}

func (valueType ValueType) Decode(content []byte) float64 {
	switch valueType {
	case Int8:
		return float64(int8(content[0]))
	case Uint8:
		return float64(content[0])
	case Int16:
		return float64(int16(binary.LittleEndian.Uint16(content)))
	case Uint16:
		return float64(binary.LittleEndian.Uint16(content))
	case Int32:
		return float64(int32(binary.LittleEndian.Uint32(content)))
	case Uint32:
		return float64(binary.LittleEndian.Uint32(content))
	case Int64:
		return float64(int64(binary.LittleEndian.Uint64(content)))
	case Uint64:
		return float64(binary.LittleEndian.Uint64(content))
	case Float32:
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(content)))
	default:
		return math.Float64frombits(binary.LittleEndian.Uint64(content))
	}
}
