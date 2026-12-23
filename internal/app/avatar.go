package app

import "context"

// Avatar returns a picture that the browser cannot load from the host by itself.
func (a *App) Avatar(ctx context.Context, host, address string) ([]byte, error) {
	gh, err := a.github(host)
	if err != nil {
		return nil, err
	}
	key := "avatar/" + host + "/" + address
	var known []byte
	if a.Store.CacheGet(key, &known) {
		return known, nil
	}
	return a.pictures.do(ctx, key, func(ctx context.Context) ([]byte, error) {
		picture, err := gh.Avatar(ctx, address)
		if err == nil {
			a.Store.CachePut(key, picture)
		}
		return picture, err
	})
}
