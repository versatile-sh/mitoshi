describe('the list of orders', () => {
  it('creates an order', () => {
    cy.visit('/')
    cy.contains('label', 'Search orders').find('input').type('1042')
    cy.contains('button', 'New order').click()
    cy.contains('label', 'Customer').find('input').type('Ana Silva')
    cy.contains('button', 'Create').click()
    cy.get('dialog').should('not.be.visible')
  })

  it('opens an order', () => {
    cy.visit('/')
    cy.contains('a', 'Open').click()
    cy.contains('h1', /^Order$/).should('be.visible')
  })
})
