package knightsvisual

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/PuerkitoBio/goquery"
	"github.com/gocolly/colly/v2"
	"golang.org/x/text/language"

	"github.com/metatube-community/metatube-sdk-go/collection/sets"
	"github.com/metatube-community/metatube-sdk-go/common/parser"
	"github.com/metatube-community/metatube-sdk-go/model"
	"github.com/metatube-community/metatube-sdk-go/provider"
	"github.com/metatube-community/metatube-sdk-go/provider/internal/scraper"
)

var (
	_ provider.MovieProvider = (*KnightsVisual)(nil)
	_ provider.MovieSearcher = (*KnightsVisual)(nil)
)

const (
	Name     = "KnightsVisual"
	Priority = 1000
)

const baseURL = "https://www.knights-visual.com"

var (
	movieIDPattern     = regexp.MustCompile(`^[1-9]\d*$`)
	worksPathPattern   = regexp.MustCompile(`^/works/[^/]+(?:/[^/]+)*/?$`)
	numberPattern      = regexp.MustCompile(`^([A-Za-z]+)-?(\d+)$`)
	releaseDatePattern = regexp.MustCompile(`発売日：\s*(\d{4}/\d{1,2}/\d{1,2})`)
	salesNumberPattern = regexp.MustCompile(`品番\p{Zs}*：\s*([A-Za-z0-9-]+)`)
)

// KnightsVisual 提供 FS.Knights Visual 官網的作品資料與番號搜尋。
type KnightsVisual struct {
	*scraper.Scraper
}

// New 建立使用官網的 KnightsVisual provider。
func New() *KnightsVisual {
	return newWithBaseURL(baseURL)
}

// newWithBaseURL 建立指定 base URL 的 provider，供隔離測試使用。
func newWithBaseURL(rawURL string) *KnightsVisual {
	return &KnightsVisual{Scraper: scraper.NewDefaultScraper(Name, rawURL, Priority, language.Japanese)}
}

// NormalizeMovieID 只接受官網文章 ID（正整數）。
func (k *KnightsVisual) NormalizeMovieID(id string) string {
	if !movieIDPattern.MatchString(id) {
		return ""
	}
	return id
}

// ParseMovieIDFromURL 由短網址直接取得文章 ID；作品頁則需讀取頁面的 shortlink。
func (k *KnightsVisual) ParseMovieIDFromURL(rawURL string) (string, error) {
	id, works, err := k.parseURL(rawURL)
	if err != nil || !works {
		return id, err
	}
	info, err := k.getMovieInfo(rawURL)
	if err != nil {
		return "", err
	}
	return info.ID, nil
}

// GetMovieInfoByID 經官方短網址轉到作品頁，並核對頁面 ID 與要求一致。
func (k *KnightsVisual) GetMovieInfoByID(id string) (*model.MovieInfo, error) {
	if id = k.NormalizeMovieID(id); id == "" {
		return nil, provider.ErrInvalidID
	}
	u := *k.URL()
	u.Path = "/"
	u.RawQuery = url.Values{"p": {id}}.Encode()
	info, err := k.getMovieInfo(u.String())
	if err != nil {
		return nil, err
	}
	if info.ID != id {
		return nil, provider.ErrInfoNotFound
	}
	return info, nil
}

// GetMovieInfoByURL 直接解析作品頁，短網址則改走 ID 查詢。
func (k *KnightsVisual) GetMovieInfoByURL(rawURL string) (*model.MovieInfo, error) {
	id, works, err := k.parseURL(rawURL)
	if err != nil {
		return nil, err
	}
	if !works {
		return k.GetMovieInfoByID(id)
	}
	return k.getMovieInfo(rawURL)
}

// NormalizeMovieKeyword 將完整番號轉為官網搜尋可命中的「大寫前綴-數字」，保留前導零。
func (k *KnightsVisual) NormalizeMovieKeyword(keyword string) string {
	m := numberPattern.FindStringSubmatch(strings.TrimSpace(keyword))
	if m == nil {
		return ""
	}
	return strings.ToUpper(m[1]) + "-" + m[2]
}

// SearchMovie 以官網搜尋表單查詢番號，逐一讀取結果作品頁核對商品番号；
// 當頁沒有命中時才沿官網的下一頁連結繼續。
func (k *KnightsVisual) SearchMovie(keyword string) ([]*model.MovieSearchResult, error) {
	number := k.NormalizeMovieKeyword(keyword)
	if number == "" {
		return nil, provider.ErrInvalidKeyword
	}

	var (
		links []string
		next  string
	)
	c := k.ClonedCollector()
	c.OnHTML(`#grid-wrapper article a[href]`, func(e *colly.HTMLElement) {
		links = append(links, e.Request.AbsoluteURL(e.Attr("href")))
	})
	c.OnHTML(`.wp-pagenavi a.nextpostslink[href]`, func(e *colly.HTMLElement) {
		if next == "" {
			next = e.Request.AbsoluteURL(e.Attr("href"))
		}
	})

	u := *k.URL()
	u.Path = "/"
	u.RawQuery = url.Values{"s": {number}}.Encode()
	results := sets.NewOrderedSetWithHash(func(r *model.MovieSearchResult) string { return r.ID })
	visited := map[string]bool{}
	for page := u.String(); page != "" && !visited[page] && results.Len() == 0; page = next {
		visited[page] = true
		links, next = nil, ""
		if err := c.Visit(page); err != nil {
			return nil, err
		}

		works := sets.NewOrderedSet[string]()
		for _, link := range links {
			if _, isWorks, err := k.parseURL(link); err == nil && isWorks {
				lu, _ := url.Parse(link)
				lu.Fragment = ""
				works.Add(lu.String())
			}
		}
		for link := range works.Iterator() {
			info, err := k.getMovieInfo(link)
			if errors.Is(err, provider.ErrInfoNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if k.NormalizeMovieKeyword(info.Number) == number {
				results.Add(info.ToSearchResult())
			}
		}
	}
	return results.AsSlice(), nil
}

// parseURL 驗證官網網址；短網址回傳其 ID，作品頁回傳 works=true（ID 需讀頁面才知道）。
func (k *KnightsVisual) parseURL(rawURL string) (id string, works bool, err error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != k.URL().Scheme || u.Host != k.URL().Host {
		return "", false, provider.ErrInvalidURL
	}
	if worksPathPattern.MatchString(u.Path) {
		return "", true, nil
	}
	if u.Path == "" || u.Path == "/" {
		if id = k.NormalizeMovieID(u.Query().Get("p")); id != "" {
			return id, false, nil
		}
	}
	return "", false, provider.ErrInvalidURL
}

// getMovieInfo 讀取並解析作品頁；轉到非作品頁（如公告）、404 或缺少必要欄位均視為查無作品。
func (k *KnightsVisual) getMovieInfo(rawURL string) (*model.MovieInfo, error) {
	var (
		info *model.MovieInfo
		err  error
	)
	c := k.ClonedCollector()
	c.ParseHTTPErrorResponse = true
	c.OnResponse(func(r *colly.Response) {
		switch {
		case r.StatusCode == http.StatusNotFound:
			err = provider.ErrInfoNotFound
		case r.StatusCode != http.StatusOK:
			err = fmt.Errorf("knightsvisual returned HTTP status %d", r.StatusCode)
		case !worksPathPattern.MatchString(r.Request.URL.Path):
			err = provider.ErrInfoNotFound
		default:
			info, err = k.parseMoviePage(r)
		}
	})
	if visitErr := c.Visit(rawURL); err == nil && visitErr != nil {
		return nil, visitErr
	}
	if err != nil {
		return nil, err
	}
	if !info.IsValid() {
		return nil, provider.ErrInfoNotFound
	}
	return info, nil
}

// parseMoviePage 依作品頁的標籤與元素用途填入資料；沒有明確來源的欄位保留零值。
func (k *KnightsVisual) parseMoviePage(r *colly.Response) (*model.MovieInfo, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(r.Body))
	if err != nil {
		return nil, err
	}
	info := &model.MovieInfo{
		Provider:      k.Name(),
		Actors:        []string{},
		Genres:        []string{},
		PreviewImages: []string{},
	}

	if href, ok := doc.Find(`link[rel=shortlink]`).Attr("href"); ok {
		if u, err := url.Parse(href); err == nil {
			info.ID = k.NormalizeMovieID(u.Query().Get("p"))
		}
	}
	if href := doc.Find(`link[rel=canonical]`).AttrOr("href", ""); href != "" {
		info.Homepage = r.Request.AbsoluteURL(href)
	}
	info.Title = strings.TrimSpace(doc.Find(`article h1.post-title`).First().Text())
	info.Maker = strings.TrimSpace(strings.Split(doc.Find(`.site-title a.custom-logo-link`).First().AttrOr("title", ""), "|")[0])

	entry := doc.Find(`article .entry-inner`).First()
	entry.Find(`table.line tr`).Each(func(_ int, tr *goquery.Selection) {
		data := tr.Find(`td.data`)
		data.Find(`br`).ReplaceWithHtml("\n")
		value := strings.TrimSpace(data.Text())
		switch strings.TrimSpace(tr.Find(`td.label`).Text()) {
		case "商品番号":
			info.Number = strings.ToUpper(value)
		case "レーベル":
			info.Label = value
		case "出演者":
			info.Actors = strings.FieldsFunc(value, func(r rune) bool {
				return unicode.IsSpace(r) || r == '、' || r == ','
			})
		case "監督":
			info.Director = value
		case "収録時間":
			info.Runtime = parser.ParseRuntime(value)
		}
	})

	if a := entry.Find(`a`).FilterFunction(func(_ int, s *goquery.Selection) bool {
		return s.ChildrenFiltered(`img`).Length() > 0 && s.Closest(`.gallery`).Length() == 0
	}).First(); a.Length() > 0 {
		if href := a.AttrOr("href", ""); href != "" {
			info.CoverURL = r.Request.AbsoluteURL(href)
		}
		if src := a.ChildrenFiltered(`img`).AttrOr("src", ""); src != "" {
			info.ThumbURL = r.Request.AbsoluteURL(src)
		}
	}

	images := sets.NewOrderedSet[string]()
	entry.Find(`.gallery .gallery-icon a[href]`).Each(func(_ int, a *goquery.Selection) {
		images.Add(r.Request.AbsoluteURL(a.AttrOr("href", "")))
	})
	info.PreviewImages = images.AsSlice()

	entry.Find(`video[src], video source[src]`).Each(func(_ int, s *goquery.Selection) {
		src := r.Request.AbsoluteURL(s.AttrOr("src", ""))
		u, err := url.Parse(src)
		if err != nil {
			return
		}
		mediaType := strings.ToLower(s.AttrOr("type", ""))
		switch {
		case strings.Contains(mediaType, "mpegurl") || strings.HasSuffix(u.Path, ".m3u8"):
			if info.PreviewVideoHLSURL == "" {
				info.PreviewVideoHLSURL = src
			}
		case mediaType == "video/mp4" || strings.HasSuffix(u.Path, ".mp4"):
			if info.PreviewVideoURL == "" {
				info.PreviewVideoURL = src
			}
		}
	})

	// 發售日只取銷售區明列的版本：同番號優先，其次下載版。
	var exactDate, dlDate string
	doc.Find(`.kvp_media_notice`).Each(func(_ int, s *goquery.Selection) {
		text := s.Find(`.info`).Text()
		date := releaseDatePattern.FindStringSubmatch(text)
		number := salesNumberPattern.FindStringSubmatch(text)
		if date == nil || number == nil {
			return
		}
		if strings.EqualFold(number[1], info.Number) && exactDate == "" {
			exactDate = date[1]
		} else if s.HasClass("dl") && dlDate == "" {
			dlDate = date[1]
		}
	})
	if exactDate != "" {
		info.ReleaseDate = parser.ParseDate(exactDate)
	} else if dlDate != "" {
		info.ReleaseDate = parser.ParseDate(dlDate)
	}
	return info, nil
}

// init 註冊 KnightsVisual movie provider。
func init() {
	provider.Register(Name, New)
}
