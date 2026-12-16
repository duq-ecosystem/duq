## 1. Owner

- [x] 1.1 `owner` takes the first sender, prints `Owner: <name> (<id>)` and asks nothing; `confirm` is removed
- [x] 1.2 `README.md` describes the owner step without a confirmation
- [ ] 1.3 Verify on production: a clean install prints `Owner: <name> (<id>)` and goes on to the next question

## 2. Key of the native engine

- [x] 2.1 Unit tests on a pseudo-terminal: the typed key is shown; a bracketed paste yields the bare key; Ctrl+V and
  Enter ask again without the provider; an empty line off a terminal asks again without the provider
- [x] 2.2 The key reader on a terminal is one `term.Terminal` in raw and bracketed paste mode; `Login` asks again after
  an empty key
- [ ] 2.3 Verify on production: a key pasted at `API key of the model provider:` is shown and accepted
