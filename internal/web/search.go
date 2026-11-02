package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"netease/internal/model"
)

// searchAPI is NetEase's public, unencrypted search endpoint (no login, no
// signing). It returns song metadata + IDs; playback still goes through the
// official web player.
const searchAPI = "https://music.163.com/api/search/get"

const browserUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

const searchLimit = 30

type searchResponse struct {
	Result struct {
		Songs []struct {
			ID      int    `json:"id"`
			Name    string `json:"name"`
			Artists []struct {
				Name string `json:"name"`
			} `json:"artists"`
			Album struct {
				Name string `json:"name"`
			} `json:"album"`
			Fee int `json:"fee"`
		} `json:"songs"`
		SongCount int `json:"songCount"`
	} `json:"result"`
}

// Search queries the public search API for page 1 and returns the song list.
func (c *Controller) Search(keyword string) ([]model.Song, error) {
	c.searchKeyword = keyword
	c.searchOffset = 0
	songs, total, err := c.search(keyword, 0)
	if err != nil {
		return nil, err
	}
	c.searchTotal = total
	c.lastResults = songs
	return songs, nil
}

// search fetches one page of results (offset is 0-based).
func (c *Controller) search(keyword string, offset int) ([]model.Song, int, error) {
	u := searchAPI + "?s=" + url.QueryEscape(keyword) +
		"&type=1&limit=" + strconv.Itoa(searchLimit) +
		"&offset=" + strconv.Itoa(offset)

	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Referer", "https://music.163.com/")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("search request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("search returned status %d", resp.StatusCode)
	}

	var sr searchResponse
	if err := json.NewDecoder(resp.Body).Decode(&sr); err != nil {
		return nil, 0, fmt.Errorf("decode search: %w", err)
	}

	songs := make([]model.Song, 0, len(sr.Result.Songs))
	for _, s := range sr.Result.Songs {
		artists := make([]string, 0, len(s.Artists))
		for _, a := range s.Artists {
			if a.Name != "" {
				artists = append(artists, a.Name)
			}
		}
		songs = append(songs, model.Song{
			ID:      strconv.Itoa(s.ID),
			Name:    s.Name,
			Artists: strings.Join(artists, " / "),
			Album:   s.Album.Name,
			VIP:     s.Fee == 1 || s.Fee == 4,
		})
	}
	return songs, sr.Result.SongCount, nil
}

// SearchNext loads the next page of the last search.
func (c *Controller) SearchNext() ([]model.Song, error) {
	offset := c.searchOffset + searchLimit
	if offset >= c.searchTotal {
		return nil, fmt.Errorf("already on the last page")
	}
	songs, _, err := c.search(c.searchKeyword, offset)
	if err != nil {
		return nil, err
	}
	c.searchOffset = offset
	c.lastResults = songs
	return songs, nil
}

// SearchPrev loads the previous page of the last search.
func (c *Controller) SearchPrev() ([]model.Song, error) {
	offset := c.searchOffset - searchLimit
	if offset < 0 {
		return nil, fmt.Errorf("already on the first page")
	}
	songs, _, err := c.search(c.searchKeyword, offset)
	if err != nil {
		return nil, err
	}
	c.searchOffset = offset
	c.lastResults = songs
	return songs, nil
}

// SearchPageInfo returns the current page number (1-based) and total pages.
func (c *Controller) SearchPageInfo() (page, pages int) {
	if c.searchTotal <= 0 {
		return 1, 1
	}
	page = c.searchOffset/searchLimit + 1
	pages = (c.searchTotal + searchLimit - 1) / searchLimit
	return page, pages
}
