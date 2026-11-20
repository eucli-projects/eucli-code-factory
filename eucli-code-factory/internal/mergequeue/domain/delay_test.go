package domain

import (
	"testing"
	"time"
)

func TestRoundDelay(t *testing.T) {
	if err := RoundDelay(-1).Validate(); err == nil {
		t.Error("负数的凑批时间应当报错")
	}
	for _, ok := range []RoundDelay{0, 30} {
		if err := ok.Validate(); err != nil {
			t.Errorf("凑批时间 %d 应当允许：%v", ok, err)
		}
	}
	if got := RoundDelay(30).Duration(); got != 30*time.Second {
		t.Errorf("Duration = %s", got)
	}
}
