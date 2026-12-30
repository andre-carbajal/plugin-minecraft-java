package loader

import (
	"context"
	"fmt"
	"sync"
)

type loaderFactory func() ServerLoader

var (
	loaderFactoriesMu sync.RWMutex
	loaderFactories   = map[string]loaderFactory{
		"vanilla":  func() ServerLoader { return NewVanillaLoader() },
		"paper":    func() ServerLoader { return NewPaperLoader() },
		"fabric":   func() ServerLoader { return NewFabricLoader() },
		"forge":    func() ServerLoader { return NewForgeLoader() },
		"neoforge": func() ServerLoader { return NewNeoForgeLoader() },
		"calcite":  func() ServerLoader { return NewCalciteLoader() },
	}
)

// RegisterLoaderForTest overrides a loader factory in tests and returns a restore callback.
func RegisterLoaderForTest(loaderType string, factory loaderFactory) func() {
	loaderFactoriesMu.Lock()
	previous, hadPrevious := loaderFactories[loaderType]
	loaderFactories[loaderType] = factory
	loaderFactoriesMu.Unlock()

	return func() {
		loaderFactoriesMu.Lock()
		defer loaderFactoriesMu.Unlock()
		if hadPrevious {
			loaderFactories[loaderType] = previous
			return
		}
		delete(loaderFactories, loaderType)
	}
}

func GetLoader(loaderType string) (ServerLoader, error) {
	loaderFactoriesMu.RLock()
	factory, ok := loaderFactories[loaderType]
	loaderFactoriesMu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("loader type '%s' not supported", loaderType)
	}
	return factory(), nil
}

func GetLoaderVersions(ctx context.Context, loaderType string, options LoaderOptions) ([]string, error) {
	loader, err := GetLoader(loaderType)
	if err != nil {
		return nil, err
	}
	return loader.GetSupportedVersions(ctx, options)
}

func GetLoaderMetadata(ctx context.Context, loaderType string, options LoaderOptions) (*LoaderMetadata, error) {
	loader, err := GetLoader(loaderType)
	if err != nil {
		return nil, err
	}
	return loader.GetMetadata(ctx, options)
}

func GetAvailableLoaders() []string {
	return []string{"vanilla", "paper", "fabric", "forge", "neoforge", "calcite"}
}
