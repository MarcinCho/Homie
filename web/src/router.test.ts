import { describe, expect, it } from 'vitest'
import { router } from './router'

describe('router', () => {
  it.each([
    ['/recipes/r1', 'recipe'],
    ['/recipes/r1/edit', 'recipe-edit'],
    ['/recipes/new', 'recipe-new'],
    ['/recipes/check', 'recipe-check'],
    ['/recipes/import', 'recipe-import'],
    ['/documents', 'documents'],
    ['/documents/new', 'document-new'],
    ['/documents/d1', 'document'],
    ['/documents/d1/edit', 'document-edit'],
    ['/tasks', 'tasks'],
    ['/payments', 'payments'],
    ['/assets', 'assets'],
    ['/calendar', 'calendar'],
    ['/register', 'register'],
    ['/register/tok', 'register-verify'],
    ['/forgot', 'forgot'],
    ['/reset/tok', 'reset'],
    ['/regulamin', 'terms'],
    ['/prywatnosc', 'privacy'],
  ])('resolves %s to %s', (path, name) => {
    expect(router.resolve(path).name).toBe(name)
  })
})
