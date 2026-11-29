package ncm

import "net/url"

// fakeClient is a test double for the music-source Client. Its handler returns
// canned JSON for each endpoint path.
type fakeClient struct {
	handler func(path string, q url.Values) ([]byte, error)
	cookie  string
}

func (f *fakeClient) Get(path string, q url.Values) ([]byte, error) {
	return f.handler(path, q)
}
func (f *fakeClient) Cookie() string     { return f.cookie }
func (f *fakeClient) SetCookie(c string) { f.cookie = c }
