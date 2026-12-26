import { DestroyRef, inject, signal, WritableSignal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Observable } from 'rxjs';
import { extractApiError } from './api-error';

export type TimedMessage = {
  readonly value: WritableSignal<string | null>;
  show: (message: string, durationMs?: number) => void;
  clear: () => void;
};

/**
 * Creates a signal-backed message that auto-clears after `defaultDurationMs`.
 * Cancels any pending timer on re-show, clear, or component/injector destruction.
 */
export function createTimedMessage(
  defaultDurationMs = 3000,
  destroyRef?: DestroyRef,
): TimedMessage {
  const ref = destroyRef ?? inject(DestroyRef);
  const value = signal<string | null>(null);
  let timerId: ReturnType<typeof setTimeout> | null = null;

  const clearTimer = (): void => {
    if (timerId !== null) {
      clearTimeout(timerId);
      timerId = null;
    }
  };

  const clear = (): void => {
    clearTimer();
    value.set(null);
  };

  const show = (message: string, durationMs = defaultDurationMs): void => {
    clearTimer();
    value.set(message);
    if (durationMs > 0) {
      timerId = setTimeout(() => {
        timerId = null;
        value.set(null);
      }, durationMs);
    }
  };

  ref.onDestroy(clearTimer);

  return { value, show, clear };
}

export type ActionRunner = {
  readonly isProcessing: WritableSignal<boolean>;
  readonly errorMessage: WritableSignal<string | null>;
  readonly successMessage: WritableSignal<string | null>;
  run: <T>(
    source$: Observable<T>,
    options: {
      onSuccess?: (result: T) => string | void;
      errorPrefix: string;
    },
  ) => void;
  clearMessages: () => void;
};

/**
 * Coordinates a single-flight async action with processing state and auto-clearing
 * success/error banners.
 */
export function createActionRunner(options?: {
  successDurationMs?: number;
  errorDurationMs?: number;
  destroyRef?: DestroyRef;
}): ActionRunner {
  const ref = options?.destroyRef ?? inject(DestroyRef);
  const isProcessing = signal(false);
  const success = createTimedMessage(options?.successDurationMs ?? 3000, ref);
  const error = createTimedMessage(options?.errorDurationMs ?? 5000, ref);

  const run = <T>(
    source$: Observable<T>,
    handlers: {
      onSuccess?: (result: T) => string | void;
      errorPrefix: string;
    },
  ): void => {
    if (isProcessing()) {
      return;
    }

    isProcessing.set(true);
    error.clear();

    source$.pipe(takeUntilDestroyed(ref)).subscribe({
      next: (result) => {
        isProcessing.set(false);
        const msg = handlers.onSuccess?.(result);
        if (msg) {
          success.show(msg);
        }
      },
      error: (err) => {
        isProcessing.set(false);
        const detail = extractApiError(err);
        error.show(detail ? `${handlers.errorPrefix}: ${detail}` : handlers.errorPrefix);
      },
    });
  };

  const clearMessages = (): void => {
    success.clear();
    error.clear();
  };

  return {
    isProcessing,
    errorMessage: error.value,
    successMessage: success.value,
    run,
    clearMessages,
  };
}
