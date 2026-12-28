package sample

import (
	"example.com/controlplane/contract"
	"testing"
)

func TestSample(t *testing.T) { contract.Check(t, Run) }
