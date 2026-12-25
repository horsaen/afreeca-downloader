package soop

import (
	"fmt"
	"horsaen/afreeca-downloader/tools"
	"time"
)

func Concurrent(index int, user []string, updates chan<- tools.ConcurrentRow) {
	bjid := user[0]
	tools.Exists("downloads/soop")

	for {
		broadNo := GetBroadNo(bjid)

		if broadNo == "" || broadNo == "0" {
			user[2] = "Offline"
			user[3] = "Offline"
			user[4] = "Offline"
			updates <- tools.SnapshotConcurrentRow(index, user)
			time.Sleep(3 * time.Second)
			continue
		}

		aid := GetStreamAid(bjid, broadNo, 0)
		server := GetStreamServer(broadNo, 0)

		if aid == "" || server == "" {
			user[2] = "Offline"
			user[3] = "Offline"
			user[4] = "Offline"
			updates <- tools.SnapshotConcurrentRow(index, user)
			time.Sleep(3 * time.Second)
			continue
		}

		master := GetMasterPlist(server, aid)
		playlist := GetStreamQualities(master, 0)

		if playlist == "" {
			user[2] = "Offline"
			user[3] = "Offline"
			user[4] = "Offline"
			updates <- tools.SnapshotConcurrentRow(index, user)
			time.Sleep(3 * time.Second)
			continue
		}

		base, stream := GetStream(server, playlist)

		if !ConcurrentDownload(index, user, bjid, broadNo, base, stream, updates) {
			user[2] = "Offline"
			user[3] = "Offline"
			user[4] = "Offline"
			updates <- tools.SnapshotConcurrentRow(index, user)
			time.Sleep(3 * time.Second)
			continue
		}
	}
}

func Start(bjid string) {
	for {
		DvrCheck(bjid)

		broadNo := GetBroadNo(bjid)
		if broadNo == "" || broadNo == "0" {
			time.Sleep(3 * time.Minute)
			continue
		}

		aid := GetStreamAid(bjid, broadNo, 0)
		server := GetStreamServer(broadNo, 0)
		if aid == "" || server == "" {
			fmt.Printf("User %s stream unavailable, rechecking in 3 minutes.\n", bjid)
			time.Sleep(3 * time.Minute)
			continue
		}

		master := GetMasterPlist(server, aid)
		playlist := GetStreamQualities(master, 0)
		if playlist == "" {
			fmt.Printf("User %s playlist unavailable, rechecking in 3 minutes.\n", bjid)
			time.Sleep(3 * time.Minute)
			continue
		}

		fmt.Printf("User %s online.\n", bjid)
		base, stream := GetStream(server, playlist)
		Download(bjid, broadNo, base, stream)
	}
}
