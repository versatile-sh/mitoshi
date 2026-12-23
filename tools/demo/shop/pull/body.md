## Why

People who come back type the same card number every time. With this change they pay with a card they saved before.

## What changes

- The checkout lists the saved cards and asks only for the security code.
- The payment service looks up the number of a saved card by itself.

## How it was checked

- [x] Unit tests of the list of cards
- [ ] Browser tests of the checkout
