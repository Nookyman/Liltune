package web

// Selectors for the CURRENT NetEase Cloud Music web app (music.163.com/#/).
//
// The site retired the `st/webplayer` SPA (it now redirects to #/login), so
// playback targets the classic hash-router app and its bottom player bar
// (#g_player / .m-playbar). These selectors were extracted from a live DOM
// dump; the stable `data-action` attributes and title text are used in
// preference to hashed CSS-module classes.
const (
	// Bottom player bar controls. The play/pause toggle is a single <a> whose
	// data-action flips between "play" (paused -> click to play) and "pause"
	// (playing -> click to pause); its class also gains "pas" while playing.
	selPlayBar     = `.m-playbar`
	selPlayPly     = `.m-playbar a[data-action="play"]`
	selPlayPas     = `.m-playbar a[data-action="pause"]`
	selPrevBtn     = `.m-playbar a[data-action="prev"]`
	selNextBtn     = `.m-playbar a[data-action="next"]`
	selModeBtn     = `.m-playbar a[data-action="mode"]`
	selWords       = `.m-playbar .words`
	selWordsName   = `.m-playbar .words .name`
	selWordsArtist = `.m-playbar .words .by`
	selPlaybarTime = `.m-playbar .time`

	// The song page content renders inside this same-origin iframe; the "播放"
	// button lives in the iframe's document, not the top document. A playable
	// song uses `u-btni-addply`; a copyright/region-blocked song uses
	// `u-btni-play u-btni-play-dis` with an explanatory title.
	selIframe     = `#g_iframe`
	selIframePlay = `a.u-btni-addply, a.u-btni-play`
)

// jsPrelude defines helpers shared by every evaluated snippet.
const jsPrelude = `
function find(sel){ return document.querySelector(sel); }
function findAll(sel){ return document.querySelectorAll(sel); }
`
