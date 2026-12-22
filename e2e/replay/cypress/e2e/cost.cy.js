describe('a short test', () => {
  for (let round = 1; round <= 40; round++) {
    it(`runs for the ${round}. time`, () => {
      cy.visit('/cart')
      cy.get('#items li').should('have.length', 2)
      cy.get('[value="4242"]').check()
      cy.get('[name=note]').type('Ring twice')
      cy.contains('button', 'Pay').click()
      cy.get('#status').should('have.text', 'Payment pending')
    })
  }
})
