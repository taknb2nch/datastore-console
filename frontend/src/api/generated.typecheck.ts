import type { components } from "./generated";

type Schemas = components["schemas"];
type Assert<T extends true> = T;
type Equal<A, B> =
  (<T>() => T extends A ? 1 : 2) extends (<T>() => T extends B ? 1 : 2)
    ? true
    : false;

export type ContractChecks = [
  Assert<Equal<Schemas["EntityPage"]["nextCursor"], string | null>>,
  Assert<Equal<Schemas["Change"]["value"], string | boolean>>,
  Assert<Equal<Schemas["Property"]["value"], unknown>>,
  Assert<Equal<Schemas["KeyPathElement"], { kind: string; id: string } | { kind: string; name: string }>>,
];
