package compiler

import (
	"github.com/lengzhao/vm/abi"
)

// ABIGenerator ABI生成模块接口
type ABIGenerator interface {
	Generate(sourceCode string) (*abi.ABI, error)
}
