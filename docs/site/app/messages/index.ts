import type { Language } from '../../src/languages';
import { en, type Messages } from './en';
import { ptBr } from './pt-br';

/** Every sentence of the site in every language, for the scripts and the tests. A page takes only its own language, from the route that stands around it. */
export const messages: Record<Language['id'], Messages> = { en, 'pt-br': ptBr };
