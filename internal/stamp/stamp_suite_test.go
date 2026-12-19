package stamp_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestStamp(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Stamp Suite")
}
