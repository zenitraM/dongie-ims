# SPDX-License-Identifier: GPL-3.0-only
#
# LuCI application for dongie-ims: a Phone tab (the standalone WebRTC UI) and
# a Settings tab backed by /etc/config/dongie-ims.

include $(TOPDIR)/rules.mk

LUCI_TITLE:=LuCI support for dongie-ims
LUCI_DESCRIPTION:=Phone and settings pages for the dongie-ims VoWiFi/VoLTE daemon.
LUCI_PKGARCH:=all
LUCI_DEPENDS:=+dongie-ims +luci-base

PKG_VERSION:=1.0
PKG_RELEASE:=1
PKG_MAINTAINER:=Alejandro Martinez <zen@itram.es>
PKG_LICENSE:=GPL-3.0-only

include $(TOPDIR)/feeds/luci/luci.mk

# call BuildPackage - OpenWrt buildroot signature
