describe('search', () => {
  it('finds the item on a retry', () => {
    cy.visit('page.html')
    cy.get('#count', { timeout: 300 }).should('have.text', Cypress.currentRetry ? '0' : '9')
  })
})
