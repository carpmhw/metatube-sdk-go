package knightsvisual

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	dt "gorm.io/datatypes"

	mt "github.com/metatube-community/metatube-sdk-go/provider"
)

const kv105Path = "/works/furasupi/nonstop/kv-105/"

func TestNormalizeMovieKeyword(t *testing.T) {
	p := New()
	for keyword, want := range map[string]string{
		"KV-105":    "KV-105",
		"kv-105":    "KV-105",
		"KV105":     "KV-105",
		"kv105":     "KV-105",
		"pwdl013":   "PWDL-013",
		"KV-105-DL": "",
		"105":       "",
		"瀬名あゆむ":     "",
	} {
		assert.Equal(t, want, p.NormalizeMovieKeyword(keyword), keyword)
	}
}

func TestParseMovieIDFromURL(t *testing.T) {
	p, server := newFixtureProvider(t, nil)

	for _, rawURL := range []string{server.URL + kv105Path, server.URL + "/?p=21542"} {
		id, err := p.ParseMovieIDFromURL(rawURL)
		require.NoError(t, err, rawURL)
		assert.Equal(t, "21542", id, rawURL)
	}

	for _, rawURL := range []string{
		"https://example.com" + kv105Path,
		server.URL + "/?s=KV-105",
		server.URL + "/?p=abc",
		server.URL + "/info/20260807/",
	} {
		_, err := p.ParseMovieIDFromURL(rawURL)
		assert.Same(t, mt.ErrInvalidURL, err, rawURL)
	}
}

func TestGetMovieInfoEntries(t *testing.T) {
	p, server := newFixtureProvider(t, nil)

	byURL, err := p.GetMovieInfoByURL(server.URL + kv105Path)
	require.NoError(t, err)
	byShortURL, err := p.GetMovieInfoByURL(server.URL + "/?p=21542")
	require.NoError(t, err)
	byID, err := p.GetMovieInfoByID("21542")
	require.NoError(t, err)

	for _, info := range []any{byURL, byShortURL, byID} {
		assert.Equal(t, byURL, info)
	}
	assert.Equal(t, Name, byURL.Provider)
	assert.Equal(t, "21542", byURL.ID)
	assert.Equal(t, "KV-105", byURL.Number)
	assert.Equal(t, server.URL+kv105Path, byURL.Homepage)
}

func TestGetMovieInfoErrors(t *testing.T) {
	p, _ := newFixtureProvider(t, map[string]string{
		"/works/kv-901/": workHTML("901", "KV-901", ""),                                              // no cover
		"/works/kv-902/": strings.Replace(workHTML("902", "KV-902", coverHTML), "shortlink", "x", 1), // no ID
	})

	for _, id := range []string{"", "abc", "0", "-1"} {
		_, err := p.GetMovieInfoByID(id)
		assert.Same(t, mt.ErrInvalidID, err, id)
	}
	for _, id := range []string{"61694", "404", "901", "902"} {
		_, err := p.GetMovieInfoByID(id)
		assert.Same(t, mt.ErrInfoNotFound, err, id)
	}

	_, err := p.GetMovieInfoByID("500")
	assert.Error(t, err)
	assert.NotErrorIs(t, err, mt.ErrInfoNotFound)
}

func TestGetMovieInfoKV105(t *testing.T) {
	p, server := newFixtureProvider(t, nil)

	info, err := p.GetMovieInfoByID("21542")
	require.NoError(t, err)
	assert.Equal(t, "106分間ノンストップ撮影ノーカット編集で生中出し23連発に長時間お掃除フェラ！！ 瀬名あゆむ", info.Title)
	assert.Equal(t, "FS.Knights Visual", info.Maker)
	assert.Equal(t, "ふらすぴ", info.Label)
	assert.Equal(t, []string{"瀬名あゆむ"}, []string(info.Actors))
	assert.Empty(t, info.Director) // only 作者 is listed
	assert.Equal(t, 106, info.Runtime)
	assert.Equal(t, "2012-12-16", formatDate(info.ReleaseDate))
	assert.Equal(t, server.URL+"/wp-content/uploads/2014/11/kv-105-00.jpg", info.CoverURL)
	assert.Equal(t, server.URL+"/wp-content/uploads/2014/11/kv-105.jpg", info.ThumbURL)
	assert.Equal(t, "https://fskv-samp01.knights-visual.com/samplemov/kv-105-samp-st.mp4?_=1", info.PreviewVideoURL)
	assert.Empty(t, info.PreviewVideoHLSURL)
	require.Len(t, info.PreviewImages, 99)
	for i, image := range info.PreviewImages {
		assert.Equal(t, fmt.Sprintf("%s/wp-content/uploads/2014/11/kv-105-%02d.jpg", server.URL, i+1), image)
	}
}

func TestGetMovieInfoKV331(t *testing.T) {
	p, server := newFixtureProvider(t, nil)

	info, err := p.GetMovieInfoByURL(server.URL + "/works/furasupi/nonstop/kv-331/")
	require.NoError(t, err)
	assert.Equal(t, "62327", info.ID)
	assert.Equal(t, "KV-331", info.Number)
	assert.Equal(t, "ひつき", info.Director)
	assert.Equal(t, []string{"吉澤友貴"}, []string(info.Actors))
	assert.Equal(t, "2026-12-04", formatDate(info.ReleaseDate))
	assert.Equal(t, server.URL+"/wp-content/uploads/2026/12/kv-331-00.jpg", info.CoverURL)
	assert.Equal(t, "https://fskv-samp01.knights-visual.com/samplemov/kv-331-samp-st.mp4?_=1", info.PreviewVideoURL)
	assert.Len(t, info.PreviewImages, 63)
}

func TestGetMovieInfoPWDL013(t *testing.T) {
	p, server := newFixtureProvider(t, nil)

	info, err := p.GetMovieInfoByID("11308")
	require.NoError(t, err)
	assert.Equal(t, "PWDL-013", info.Number)
	assert.Equal(t, "ピンキーweb DL-013", info.Title)
	assert.Equal(t, "マニアック投稿", info.Label)
	assert.Equal(t, 24, info.Runtime)
	assert.Equal(t, "2010-04-16", formatDate(info.ReleaseDate))
	assert.Equal(t, server.URL+"/wp-content/uploads/2014/11/pwdl-013.jpg", info.CoverURL)
	assert.Equal(t, "http://demokv.uzzone.jp/wp-content/uploads/2014/11/pwdl-013.jpg", info.ThumbURL)
	assert.Empty(t, info.PreviewVideoURL)
	assert.Empty(t, info.PreviewVideoHLSURL)
	assert.Len(t, info.PreviewImages, 13)
}

func TestGetMovieInfoPartialMedia(t *testing.T) {
	p, _ := newFixtureProvider(t, map[string]string{
		"/works/kv-903/": workHTML("903", "KV-903", coverHTML+
			`<tr><td class="label">出演者</td><td class="data">天馬ゆい　夏白麻矢 一条みお<br />
ダダッチ</td></tr>`+
			`<video><source type="application/x-mpegURL" src="https://cdn.example/kv-903/playlist.m3u8?token=1" /></video>`+
			`<a href="https://cdn.example/kv-903-mp.zip">DL</a>`,
		) + salesHTML("dl", "KV-903-DL", "2020/01/01") + salesHTML("dvd", "KV-903", "2020/02/02"),
	})

	info, err := p.GetMovieInfoByID("903")
	require.NoError(t, err)
	assert.Equal(t, []string{"天馬ゆい", "夏白麻矢", "一条みお", "ダダッチ"}, []string(info.Actors))
	assert.Equal(t, "https://cdn.example/kv-903/playlist.m3u8?token=1", info.PreviewVideoHLSURL)
	assert.Empty(t, info.PreviewVideoURL)
	assert.Empty(t, info.PreviewImages)
	assert.Equal(t, "2020-02-02", formatDate(info.ReleaseDate)) // exact number first
}

func TestSearchMovie(t *testing.T) {
	p, _ := newFixtureProvider(t, nil)

	for _, keyword := range []string{"KV-105", "kv-105", "KV105", "kv105"} {
		results, err := p.SearchMovie(p.NormalizeMovieKeyword(keyword))
		require.NoError(t, err, keyword)
		require.Len(t, results, 1, keyword)
		assert.Equal(t, "21542", results[0].ID)
		assert.Equal(t, "KV-105", results[0].Number)
	}

	results, err := p.SearchMovie(p.NormalizeMovieKeyword("pwdl013"))
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "11308", results[0].ID)
	assert.Equal(t, "PWDL-013", results[0].Number)
}

func TestSearchMovieNextPage(t *testing.T) {
	var searches []string
	p, server := newFixtureProvider(t, map[string]string{
		"/works/kv-1050/": workHTML("1050", "KV-1050", coverHTML),
	})
	server.Config.Handler = recordSearches(server.Config.Handler, &searches)

	results, err := p.SearchMovie("KV-331")
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "62327", results[0].ID)
	assert.Equal(t, []string{"/?s=KV-331", "/page/2/?s=KV-331"}, searches)

	searches = nil
	results, err = p.SearchMovie("PWDL-013")
	require.NoError(t, err)
	assert.Len(t, results, 1)
	assert.Equal(t, []string{"/?s=PWDL-013"}, searches) // stop after a hit
}

func TestSearchMovieNoMatch(t *testing.T) {
	p, _ := newFixtureProvider(t, map[string]string{
		"/works/kv-1050/": workHTML("1050", "KV-1050", coverHTML),
	})

	results, err := p.SearchMovie("KV-999")
	require.NoError(t, err)
	assert.Empty(t, results)
}

func TestSearchMovieTransportError(t *testing.T) {
	p, server := newFixtureProvider(t, nil)
	server.Close()

	_, err := p.SearchMovie("KV-105")
	assert.Error(t, err)
}

// newFixtureProvider 以本機樣本伺服器模擬官網，extra 可補上額外的作品頁。
func newFixtureProvider(t *testing.T, extra map[string]string) (*KnightsVisual, *httptest.Server) {
	t.Helper()
	pages := map[string]string{
		kv105Path:                                readFixture(t, "kv-105.html"),
		"/works/furasupi/nonstop/kv-331/":        readFixture(t, "kv-331.html"),
		"/works/maniac/pinky/pinkyweb/pwdl-013/": readFixture(t, "pwdl-013.html"),
		"/info/20260807/":                        readFixture(t, "info.html"),
		"/?s=KV-105":                             readFixture(t, "search-kv-105.html"),
		"/?s=PWDL-013": searchHTML("/page/2/?s=PWDL-013",
			"/works/maniac/pinky/pinkyweb/pwdl-013/"),
		"/?s=KV-331": searchHTML("/page/2/?s=KV-331",
			"/works/kv-1050/"),
		"/page/2/?s=KV-331": searchHTML("",
			"/works/furasupi/nonstop/kv-331/", "/works/furasupi/nonstop/kv-331/"),
		"/?s=KV-999": searchHTML("",
			"/works/kv-1050/"),
	}
	redirects := map[string]string{
		"21542": kv105Path,
		"62327": "/works/furasupi/nonstop/kv-331/",
		"11308": "/works/maniac/pinky/pinkyweb/pwdl-013/",
		"61694": "/info/20260807/",
	}
	for path, page := range extra {
		pages[path] = page
		id := strings.TrimPrefix(strings.TrimSuffix(path, "/"), "/works/kv-")
		redirects[id] = path
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" && r.URL.Query().Has("p") {
			switch id := r.URL.Query().Get("p"); id {
			case "500":
				w.WriteHeader(http.StatusInternalServerError)
			default:
				if path, ok := redirects[id]; ok {
					http.Redirect(w, r, path, http.StatusMovedPermanently)
					return
				}
				http.NotFound(w, r)
			}
			return
		}
		page, ok := pages[r.URL.RequestURI()]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		_, _ = w.Write([]byte(strings.ReplaceAll(page, "https://www.knights-visual.com", "http://"+r.Host)))
	}))
	t.Cleanup(server.Close)
	return newWithBaseURL(server.URL), server
}

// recordSearches 記錄搜尋頁請求，用於確認分頁行為。
func recordSearches(next http.Handler, searches *[]string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("s") {
			*searches = append(*searches, r.URL.RequestURI())
		}
		next.ServeHTTP(w, r)
	})
}

// readFixture 讀取 testdata 內的官網精簡樣本。
func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)
	return string(data)
}

const coverHTML = `<p><a href="/wp-content/uploads/cover.jpg"><img class="alignleft" src="/wp-content/uploads/thumb.jpg" /></a></p>`

// workHTML 產生最小作品頁，body 放在商品表格之外的內文區。
func workHTML(id, number, body string) string {
	return fmt.Sprintf(`<!DOCTYPE html><html><head>
<link rel="canonical" href="https://www.knights-visual.com/works/kv-%[1]s/" />
<link rel='shortlink' href='https://www.knights-visual.com/?p=%[1]s' />
</head><body>
<p class="site-title"><a class="custom-logo-link" href="https://www.knights-visual.com/" rel="home" title="FS.Knights Visual | ホームページ">ふらすぴ</a></p>
<article class="post-%[1]s post"><h1 class="post-title entry-title">作品 %[2]s</h1>
<div class="entry-inner">
<table class="line"><tbody>
<tr><td class="label">商品番号</td><td class="data">%[2]s</td></tr>
%[3]s
</tbody></table>
</div></article>
`, id, number, body)
}

// salesHTML 產生側欄的販售版本區塊。
func salesHTML(media, number, date string) string {
	return fmt.Sprintf(`<div class="kvp_media_notice %s"><div class="info"><span class="label_block">発売日：</span>%s<br /><span class="label_block">品番　：</span>%s</div></div>`,
		media, date, number)
}

// searchHTML 產生含公告、重複連結與側欄連結的搜尋頁。
func searchHTML(next string, works ...string) string {
	var sb strings.Builder
	sb.WriteString(`<!DOCTYPE html><html><body><div id="grid-wrapper" class="post-list">
<article class="post category-info"><div class="post-thumbnail"><a href="https://www.knights-visual.com/info/20260807/"></a></div>
<h2 class="post-title entry-title"><a href="https://www.knights-visual.com/info/20260807/">お知らせ</a></h2></article>`)
	for _, work := range works {
		fmt.Fprintf(&sb, `<article class="post"><div class="post-thumbnail"><a href="https://www.knights-visual.com%[1]s"></a>
<a class="post-comments" href="https://www.knights-visual.com%[1]s#comments">1</a></div>
<h2 class="post-title entry-title"><a href="https://www.knights-visual.com%[1]s">作品</a></h2></article>`, work)
	}
	sb.WriteString(`</div><div class='wp-pagenavi' role='navigation'>`)
	if next != "" {
		fmt.Fprintf(&sb, `<a class="nextpostslink" rel="next" href="https://www.knights-visual.com%s">»</a>`, next)
	}
	sb.WriteString(`</div><ul id="recentcomments"><li><a href="https://www.knights-visual.com/works/furasupi/nonstop/kv-331/">kv-331</a></li></ul></body></html>`)
	return sb.String()
}

// formatDate 將日期轉為 YYYY-MM-DD 以便比對。
func formatDate(d dt.Date) string {
	return time.Time(d).Format(time.DateOnly)
}
