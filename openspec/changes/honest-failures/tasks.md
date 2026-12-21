## 1. Connectors

- [x] 1.1 The tests of `An address of a connected host gets its own name`, `An approved connection does not become another connector`, `A name is not free when the store fails`; D-1
- [x] 1.2 The test of `A refresh fails as the core when the core fails`; D-2
- [ ] 1.3 The close of a session is logged; D-3
- [x] 1.4 The test of `A removal that fails keeps no secret without its connector`; D-4
- [x] 1.5 The test of `A removed connector ends its sign-in silently`; D-5
- [x] 1.6 The test of `A result is cut between characters`; D-6
- [x] 1.7 D-13

## 2. Engines

- [x] 2.1 The test of `A late error of a tool does not fail the next step`; D-7
- [ ] 2.2 The test of `A long line of standard error is read whole`; D-8
- [ ] 2.3 D-9; the test of `A step's tools are called with the arguments journaled`, D-10
- [ ] 2.4 D-11

## 3. Discovery

- [ ] 3.1 The tests of `A call of a tool with an unreadable schema is refused` and `A search passes a tool with an unreadable schema`; D-12

## 4. Checks

- [ ] 4.1 Build, linter, unit tests, integration tests, `openspec validate --all --strict`; the count of working code before and after

## 5. Production

- [ ] 5.1 Deploy and verify on the production installation the scenarios `The owner connects a second address of a connected host` and `A tool answers after its approval on a vendor's runtime`
