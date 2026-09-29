package app

import (
	"fmt"
	"testing"
)

func TestDiagStages(t *testing.T) {
	a, err := New()
	if err != nil {
		t.Skip(err)
	}
	all, err := a.allChats()
	fmt.Println("allChats:", len(all), "err:", err)
	vis, err := a.visibleChats()
	fmt.Println("visibleChats:", len(vis), "err:", err)
	kids, err := a.checkoutChatCommandChildren()
	fmt.Println("menu children:", len(kids), "err:", err)

	ignored, pinned := 0, 0
	for _, c := range all {
		if c.Settings.Ignored {
			ignored++
		}
		if c.Settings.Pinned {
			pinned++
		}
	}
	fmt.Println("ignored:", ignored, "pinned:", pinned)
}
