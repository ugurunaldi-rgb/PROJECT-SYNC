import logo from "./img/flingsync.svg";
import { link } from "./nav";

// The FlingSync logo, linking to href. Drawn for dark backgrounds; its size is set in CSS.
export default function Brand({ href }: { href: string }) {
  return <a className="brand" {...link(href)}><img src={logo} alt="FlingSync" width="157" height="30" /></a>;
}
