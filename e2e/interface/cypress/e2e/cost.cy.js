describe('a short test', () => {
  for (let round = 1; round <= 40; round++) {
    it(`runs for the ${round}. time`, () => {
      cy.visit('/')
      cy.contains('label', 'Search orders').find('input').type('1042')
      cy.contains('button', 'New order').click()
      cy.contains('button', 'Cancel').click()
      cy.contains('a', 'Open').click()
      cy.contains('button', 'Pay').click()
    })
  }
})
