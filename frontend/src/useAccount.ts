import { reactive, ref } from "vue";
import * as Account from "../bindings/github.com/CheatersUnited/Hexolium/internal/desktop/accountservice";
import type { AccountState, Publication } from "../bindings/github.com/CheatersUnited/Hexolium/internal/desktop/models";
import type { Device, Provider } from "../bindings/github.com/CheatersUnited/Hexolium/internal/nucleus/models";
import type { Provider as DonationProvider } from "../bindings/github.com/CheatersUnited/Hexolium/donation/models";
import type { Attempt } from "./useWorkshop";

export type { Device, DonationProvider, Provider, Publication };
export type AccountModel = ReturnType<typeof useAccount>;

export function useAccount(attempt: Attempt) {
  const state = ref<AccountState | null>(null);
  const providers = ref<Provider[]>([]);
  const donationProviders = ref<DonationProvider[]>([]);
  const devices = ref<Device[]>([]);
  const publications = ref<Publication[]>([]);
  const waiting = ref(false);

  async function load() {
    state.value = await Account.State();
    if (!state.value.available) {
      return;
    }

    if (!state.value.signedIn) {
      devices.value = [];
      publications.value = [];
      providers.value = await Account.Providers();
      return;
    }

    [donationProviders.value, devices.value, publications.value] = await Promise.all([
      Account.DonationProviders(),
      Account.Devices(),
      Account.Publications(),
    ]);
  }

  async function change(action: () => Promise<unknown>): Promise<boolean> {
    let done = false;
    await attempt(async () => {
      try {
        await action();
        done = true;
      } finally {
        await load();
      }
    });
    return done;
  }

  async function signIn(provider: string) {
    waiting.value = true;
    await attempt(async () => {
      try {
        await Account.SignIn(provider);
      } catch (error) {
        if (waiting.value) {
          throw error;
        }
      }

      await load();
    });
    waiting.value = false;
  }

  return reactive({
    state,
    providers,
    donationProviders,
    devices,
    publications,
    waiting,
    load: () => attempt(load),
    signIn,
    cancelSignIn: () => {
      waiting.value = false;
      return attempt(() => Account.CancelSignIn());
    },
    signOut: () => change(() => Account.SignOut()),
    rename: (name: string) => change(() => Account.Rename(name)),
    remove: () => change(() => Account.Delete()),
    setDonation: (provider: string, handle: string) => change(() => Account.SetDonation(provider, handle)),
    removeDonation: (provider: string) => change(() => Account.RemoveDonation(provider)),
    endDevice: (id: string) => change(() => Account.EndDevice(id)),
    publish: (notes: string) => change(() => Account.Publish(notes)),
    withdraw: (packId: string) => change(() => Account.Withdraw(packId)),
  });
}
