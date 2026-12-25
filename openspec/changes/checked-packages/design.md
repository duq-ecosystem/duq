# Design: checked-packages

`catalogue.checked` takes the connector in place of its address. It compares by `same`, the one rule of what is one server, and for a package by its version too. Its two callers, the search and the card of `connectors_connect`, have the connector already.
