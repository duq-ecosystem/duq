## ADDED Requirements

### Requirement: A kept sign-in is read in one place and holds a token

The client of the servers SHALL read a kept sign-in by one function, where a session is given it and where a renewal
reads the one kept last. A kept sign-in without a token SHALL be the error `the kept sign-in has no token`, Duq's
own: no failure of the server, and the token endpoint is not asked. A kept sign-in whose token has no refresh token
SHALL give its token as it is.

#### Scenario: Pipeline: A session given a kept sign-in without a token ends with Duq's error

- **GIVEN** a server whose `OAuth` holds the grant `{}`
- **WHEN** the client of the servers reads its tools
- **THEN** it returns no failure and an error that holds `the kept sign-in has no token`, and the token endpoint is
  not asked

#### Scenario: Pipeline: A renewal that reads a kept sign-in without a token ends with Duq's error

- **GIVEN** a server whose `OAuth` holds a grant with an expired token, and whose `Grants` keep `{}` last
- **WHEN** the client of the servers reads its tools
- **THEN** it returns no failure and an error that holds `the kept sign-in has no token`, and the token endpoint is
  not asked

#### Scenario: Pipeline: A kept sign-in without a refresh token gives its token

- **GIVEN** a server whose `OAuth` holds a grant with a token the server lets in and no refresh token
- **WHEN** the client of the servers reads its tools
- **THEN** it returns the tools, and the token endpoint is not asked
