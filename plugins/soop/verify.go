package soop

import (
	"fmt"
	"horsaen/afreeca-downloader/tools"
	"io"
	"time"
)

func CheckOnline(bjid string) bool {
	res, err := tools.GetWithRetry(httpClient, "https://api-channel.sooplive.co.kr/v1.1/channel/"+bjid+"/home/section/broad", 3, time.Second)

	if err != nil || res == nil {
		return false
	}

	defer res.Body.Close()

	body, _ := io.ReadAll(res.Body)

	return len(body) > 0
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
