import type { ProductKey } from '../routes';
import type { Translations } from './types';
import { about } from './about';
import { features } from './features';
import { pricing } from './pricing';
import { security } from './security';

export { identity } from './identity';
export const product = { about, features, pricing, security } satisfies Record<ProductKey, Translations>;
export const reviewed = '2026-12-15';
