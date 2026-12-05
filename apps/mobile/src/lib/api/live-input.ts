/** In-memory ordering only: input that waited too long or crossed a failed
 * connection is discarded. The server remains the authority for expiry. */
export class LiveInputQueue {
  private tail: Promise<unknown> = Promise.resolve();
  private generation = 0;

  send<T>(action: () => Promise<T>, now = Date.now): Promise<T> {
    const pressed = now();
    const generation = this.generation;
    const result = this.tail.then(async () => {
      if (generation !== this.generation || now() - pressed >= 2000) {
        throw new Error(
          "This remote key expired. Press again while connected.",
        );
      }
      try {
        return await action();
      } catch (error) {
        this.generation++;
        throw error;
      }
    });
    this.tail = result.catch(() => undefined);
    return result;
  }
}
