package api

import (
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestChineseSubtitlePageSources(t *testing.T) {
	movie := subtitleMediaQuery{Title: "荒野猎人", English: "The Revenant", Year: "2015"}
	subHD, err := html.Parse(strings.NewReader(`
		<div class="position-relative"><a href="/a/match">荒野猎人</a><a href="/a/match">2160p HEVC</a>
		    <div class="text-truncate"><span>简体</span><span>双语</span></div></div>
		<div class="position-relative"><a href="/a/english">荒野猎人</a><a href="/a/english">1080p</a>
		    <div class="text-truncate"><span>英语</span></div></div>
		<div class="position-relative"><a href="https://untrusted.example/a/1">荒野猎人</a>
		    <a href="https://untrusted.example/a/1">2160p</a><div class="text-truncate"><span>简体</span></div></div>`))
	if err != nil {
		t.Fatal(err)
	}
	got := parseSubHD(subHD, movie, true)
	if len(got) != 1 || !got[0].PageOnly || got[0].URL != "https://subhd.tv/a/match" || got[0].Language != "简体 · 双语" {
		t.Fatalf("SubHD results: %+v", got)
	}

	assrt, err := html.Parse(strings.NewReader(`
		<div class="subitem"><a class="introtitle" href="/xml/sub/1/101.xml">The.<span>Revenant</span>.2015.1080p</a>
		    <span id="sublangcht"></span></div>
		<div class="subitem"><a class="introtitle" href="/xml/sub/1/102.xml">The Revenant (2009)</a>
		    <span id="sublangchs"></span></div>
		<div class="subitem"><a class="introtitle" href="/xml/sub/1/103.xml">The Revenant (2015)</a>
		    <span id="sublangeng"></span></div>`))
	if err != nil {
		t.Fatal(err)
	}
	got = parseAssrt(assrt, movie)
	if len(got) != 1 || got[0].URL != "https://assrt.net/xml/sub/1/101.xml" || got[0].Language != "繁体" {
		t.Fatalf("Assrt results: %+v", got)
	}
}

func TestSubtitlePageEpisodeMatch(t *testing.T) {
	episode := subtitleMediaQuery{Title: "示例剧", English: "Example", IsEpisode: true, Season: 1, Episode: 2}
	if !episode.matchesRelease("示例剧", "Example.S01E02.zh") ||
		episode.matchesRelease("示例剧", "Example.S01E03.zh") ||
		episode.matchesRelease("示例剧", "Example.S02E02.zh") {
		t.Fatal("episode matching accepted an incorrect season or episode")
	}
}
