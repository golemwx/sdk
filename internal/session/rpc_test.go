package session

import (
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/durationpb"
)

// TestLeaseDuration 验证 RPC 不接受缺失、非正数或溢出的租约时长
func TestLeaseDuration(test *testing.T) {
	for _, value := range []*durationpb.Duration{nil, {}, durationpb.New(-time.Second), {Seconds: 315576000000}, {Seconds: 1, Nanos: -1}} {
		if _, err := leaseDuration(value); err == nil {
			test.Fatalf("非法租约时长应拒绝：%v", value)
		}
	}
	if actual, err := leaseDuration(durationpb.New(90 * time.Second)); err != nil || actual != 90*time.Second {
		test.Fatalf("有效租约时长丢失：%v %v", actual, err)
	}
}
