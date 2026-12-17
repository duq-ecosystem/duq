## MODIFIED Requirements

### Requirement: Every link is drawn by one function of the screen
The pairing SHALL show its link through the one `Link` of the screen: `<prompt>:`, the whole link on the next row as one
run of characters that the terminal wraps itself, the hint line of `link-buttons`, and the QR code by the pairing's
rule. The link's rows SHALL NOT be written again while the owner uses it, and no mouse tracking mode or alternate screen
SHALL be turned on. The sign-in screen SHALL show no link.

#### Scenario: Pipeline: The link is one line the terminal wraps at 40, 80 and 120 columns
- **GIVEN** links of the forms of the pairing's link, of a short authorization link and of a long one, on terminals of
  40, 80 and 120 columns
- **WHEN** each is shown by the pairing, then its wait, while focus leaves and returns
- **THEN** the output without its hyperlink sequences holds the link once as one run of characters, the hyperlink
  carries the exact link, the rows under the prompt joined are the link and are the same after the wait, and no
  sequence turns on a mouse tracking mode or the alternate screen
