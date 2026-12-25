package soop

import (
	"fmt"
	"time"
)

func CheckOnline(bjid string) bool {
	broadNo := GetBroadNo(bjid)
	return broadNo != "" && broadNo != "0"
}

func DvrCheck(bjId string) bool {
	for {
		if CheckOnline(bjId) {
			return true
		}
		fmt.Printf("User %s offline, rechecking in 3 minutes.\n", bjId)
		time.Sleep(3 * time.Minute)
	}
}

// todo
// func CheckExists(bjid string) bool {

// }
