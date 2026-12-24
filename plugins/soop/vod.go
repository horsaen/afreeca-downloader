package soop

import (
	"encoding/json"
	"fmt"
	"horsaen/afreeca-downloader/tools"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type UserVod struct {
	Data []struct {
		TitleNo   int `json:"title_no"`
		StationNo int `json:"station_no"`
	} `json:"data"`
	Links struct {
		Next string `json:"next"`
	} `json:"links"`
}

type Vod struct {
	Result int `json:"result"`
	Data   struct {
		Bjid  string `json:"bj_id"`
		Files []struct {
			File string `json:"file"`
		} `json:"files"`
	} `json:"data"`
}

func UserVods(bjid string) {
	os.MkdirAll("downloads/soop/"+bjid+"/vods", os.ModePerm)
	fmt.Println("Grabbing user vods")
	titles := GetUserVods(bjid)

	fmt.Println(strconv.Itoa(len(titles)) + " vods found")
	fmt.Println("Grabbing user's playlist urls, this might take a while..")

	var playlists []string
	for i, t := range titles {
		files, _ := GetVideoManifest(t)
		playlists = append(playlists, files...)
		fmt.Printf("\r%d playlist files found | Searched %d/%d vods", len(playlists), i+1, len(titles))
	}

	tools.WriteToFile("downloads/soop/"+bjid+"/vods/vod.txt", playlists)
	fmt.Println("\nPlaylists archived to downloads/" + bjid + "vod.txt")
	fmt.Println("Downloading vods")

	for _, p := range playlists {
		DownloadPlaylistVod(p, bjid)
	}
}

// i don't want to declare this but i gottta
type VodThing struct {
	Files []string
	BJID  string
}

func DownloadUserVod(titleNos string) {
	vods := strings.Split(titleNos, " ")

	var playlists []VodThing
	for _, vod := range vods {
		files, bjid := GetVideoManifest(vod)
		playlists = append(playlists, VodThing{
			Files: files,
			BJID:  bjid,
		})
	}

	for _, vod := range playlists {
		os.MkdirAll("downloads/soop/"+vod.BJID+"/vods", os.ModePerm)
		tools.WriteToFile("downloads/soop/"+vod.BJID+"/vods/vod.txt", vod.Files)
		fmt.Println("\nPlaylists archived to downloads/" + vod.BJID + "/vod.txt")

		fmt.Println("Downloading vod")

		for _, p := range vod.Files {
			DownloadPlaylistVod(p, vod.BJID)
		}
	}

}

func GetUserVods(bjid string) []string {
	url := "https://chapi.sooplive.co.kr/api/" + bjid + "/vods/all/streamer"

	var playlists []string

	for url != "" {
		currentURL := url
		resp, err := tools.DoWithRetry(httpClient, func() (*http.Request, error) {
			return http.NewRequest("GET", currentURL, nil)
		}, 3, time.Second)
		if err != nil || resp == nil {
			break
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			break
		}

		var userVod UserVod
		if err := json.Unmarshal(body, &userVod); err != nil {
			break
		}

		for _, v := range userVod.Data {
			playlists = append(playlists, strconv.Itoa(v.TitleNo))
		}

		url = userVod.Links.Next
	}

	return playlists
}

func GetVideoManifest(titleNo string) ([]string, string) {
	url := "https://api.m.sooplive.co.kr/station/video/a/view"

	payload := fmt.Sprintf(
		"nTitleNo=%s&nApiLevel=11&nPlaylistIdx=0",
		titleNo,
	)

	cookies := tools.LoadCookies("soop")

	resp, err := tools.DoWithRetry(httpClient, func() (*http.Request, error) {
		req, err := http.NewRequest("POST", url, strings.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64; rv:144.0) Gecko/20100101 Firefox/144.0")
		req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
		req.Header.Set("Accept-Language", "en-US,en;q=0.5")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", "AuthTicket="+cookies[0])
		return req, nil
	}, 3, time.Second)

	if err != nil || resp == nil {
		return nil, ""
	}

	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	var vod Vod
	json.Unmarshal(body, &vod)

	var files []string
	for _, f := range vod.Data.Files {
		files = append(files, f.File)
	}

	return files, vod.Data.Bjid
}
