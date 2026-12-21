describe('checkout', () => {
  it('shows the total', () => {
    cy.visit('page.html')
    cy.get('#total', { timeout: 500 }).should('have.text', '42')
  })
  it('shows the title', () => {
    cy.visit('page.html')
    cy.contains('h1', 'Shop')
  })
})
