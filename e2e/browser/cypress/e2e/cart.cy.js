describe('cart', () => {
  it('adds an item', () => {
    cy.visit('page.html')
    cy.get('#add').click()
    cy.get('#count').should('have.text', '1')
  })
  it('removes an item')
})
