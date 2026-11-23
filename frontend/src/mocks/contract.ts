// Type-only check that the mock services answer like the Go services: every service and function
// the generated bindings export must exist in the mocks, accept what the bindings accept and answer
// what they answer. `task check` compiles it against freshly generated bindings, so a Go DTO or
// signature change the mocks do not follow fails the type check instead of passing every E2E test.
// Go nil slices make every slice "T[] | null" in the bindings; the frontend never sends null, so
// parameters are compared without it. Go string enums become TypeScript enums; they are compared
// by their values (without the Go zero value "").
import type * as Real from "../../bindings/financeplus/services/index";
import type * as Mock from "./services";

type Values<T> = T extends string
  ? string extends T
    ? T
    : Exclude<`${T}`, "">
  : T extends (infer E)[]
    ? Values<E>[]
    : T extends object
      ? { [K in keyof T]: Values<T[K]> }
      : T;
type Sent<T> = T extends null
  ? never
  : T extends string
    ? Values<T>
    : T extends (infer E)[]
      ? Sent<E>[]
      : T extends object
        ? { [K in keyof T]: Sent<T[K]> }
        : T;
type SentArgs<A extends unknown[]> = { [K in keyof A]: Sent<A[K]> };
type Like<F> = F extends (...args: infer A) => PromiseLike<infer R>
  ? (...args: SentArgs<A>) => Promise<Values<R>>
  : never;
type Service<S> = { [F in keyof S as S[F] extends (...args: never[]) => unknown ? F : never]: Like<S[F]> };
type Services = { [K in keyof typeof Real as (typeof Real)[K] extends object ? K : never]: Service<(typeof Real)[K]> };

export const mocksAnswerLikeTheBindings = (mock: typeof Mock): Services => mock;
