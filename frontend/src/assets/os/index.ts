import alma from "./alma.svg";
import alpine from "./alpine.svg";
import amazon from "./amazon.svg";
import arch from "./arch.svg";
import centos from "./centos.svg";
import debian from "./debian.svg";
import fedora from "./fedora.svg";
import freebsd from "./freebsd.svg";
import kali from "./kali.svg";
import linux from "./linux.svg";
import macos from "./macos.svg";
import mint from "./mint.svg";
import netbsd from "./netbsd.svg";
import openbsd from "./openbsd.svg";
import opensuse from "./opensuse.svg";
import oracle from "./oracle.svg";
import rhel from "./rhel.svg";
import rocky from "./rocky.svg";
import ubuntu from "./ubuntu.svg";
import windows from "./windows.svg";

/** 系统标识到真实 logo 文件的映射。 */
export const osLogoMap: Record<string, string> = {
  ubuntu,
  debian,
  centos,
  rhel,
  fedora,
  arch,
  alpine,
  opensuse,
  rocky,
  alma,
  amazon,
  oracle,
  mint,
  kali,
  windows,
  macos,
  freebsd,
  openbsd,
  netbsd,
  linux,
};
