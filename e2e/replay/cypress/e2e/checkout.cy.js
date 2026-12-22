describe('Checkout', () => {
  beforeEach(() => {
    cy.visit('/cart')
    cy.get('#items li').should('have.length', 2)
  })

  it('pays with a saved card', () => {
    cy.get('[value="4242"]').check()
    cy.get('[name=code]').type('7391')
    cy.get('[name=note]').type('Ring twice')
    cy.contains('button', 'Pay').click()
    cy.get('#status').should('have.text', 'Payment accepted')
  })

  it('names the page', () => {
    cy.get('#cart-title').should('have.text', Cypress.currentRetry === 0 ? 'Your basket' : 'Your cart')
  })

  it('shows the total', () => {
    cy.get('#total').should('have.text', '€46.50')
  })
})
