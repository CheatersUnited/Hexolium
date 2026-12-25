import { createApp } from "vue";
import "@fontsource-variable/archivo/wdth.css";
import "./styles/main.scss";
import App from "./App.vue";

createApp(App).directive("focus", { mounted: (element: HTMLElement) => element.focus() }).mount("#app");
