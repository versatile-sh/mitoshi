/** A request whose address is written as in a page, where no page is open. */
export class LocalRequest extends Request {
  public constructor(input: RequestInfo | URL, init?: RequestInit) {
    super(input instanceof Request ? input : new URL(input, 'http://127.0.0.1/'), init)
  }
}
