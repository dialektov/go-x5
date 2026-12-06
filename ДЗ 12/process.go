package process

import (
	"context"
	"sync"
)

func Run(ctx context.Context, count int, workers int, task func(context.Context, int) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if count <= 0 {
		return nil
	}
	if workers < 1 {
		workers = 1
	}
	if task == nil {
		return nil
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan int)
	errCh := make(chan error, 1)
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case index, ok := <-jobs:
					if !ok {
						return
					}
					if err := task(ctx, index); err != nil {
						select {
						case errCh <- err:
							cancel()
						default:
						}
					}
				}
			}
		}()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(jobs)
		for index := 0; index < count; index++ {
			select {
			case <-ctx.Done():
				return
			case jobs <- index:
			}
		}
	}()

	wg.Wait()

	select {
	case err := <-errCh:
		return err
	default:
		return ctx.Err()
	}
}
