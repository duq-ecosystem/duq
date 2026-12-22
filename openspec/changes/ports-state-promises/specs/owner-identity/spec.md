## ADDED Requirements

### Requirement: A person Duq knows who is not the owner is a stranger
A sender whose account resolves to a user who is not the owner SHALL be treated as a sender Duq does not know: a
text SHALL get the stranger's reply, a press on an approval card and a press on a choice SHALL be ignored, and
nothing of them SHALL be kept. `identity.Identity.Resolve` SHALL say that the user it returns may be a person who
is not the owner.

#### Scenario: Pipeline: A person Duq knows who is not the owner is a stranger
- **GIVEN** an agent whose identity resolves the account `41` to a user who is not the owner, with a command of the
  core `probe`
- **WHEN** `41` sends `hello`, presses the approval card `1-1`, or presses the choice `probe:one`
- **THEN** the text is answered `This is a private assistant. It does not talk to strangers.` and the presses with
  nothing, the journal gains no event, and `probe` does not run

### Requirement: The identity in memory holds a person who is not the owner
`internal/identity/identitytest` SHALL hold a person who is not the owner, made by a method of the identity in
memory that tests alone call; the port SHALL gain no method for it. The contract of the port SHALL pass on the
identity in memory beside such a person.

#### Scenario: Pipeline: The identity in memory holds a person who is not the owner
- **GIVEN** an identity in memory that was made to know the account `7` of the channel `one`
- **WHEN** the contract of the identity port runs on it
- **THEN** every case passes, and the account `7` resolves to the same user, who has an identifier and is not the
  owner
