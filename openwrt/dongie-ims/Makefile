# SPDX-License-Identifier: GPL-3.0-only
#
# OpenWrt package for dongie-ims and its CGI shim.
#
# The source is the dongie-ims repository itself: the daemon is the root
# module, while the CGI shim lives in openwrt/dongie-cgi. Both are built here
# from the same checkout so their API and config schemas cannot drift.
#
# Before a release, pin PKG_SOURCE_VERSION to the commit being packaged.

include $(TOPDIR)/rules.mk

PKG_NAME:=dongie-ims
PKG_VERSION:=0.4.0
PKG_RELEASE:=1

PKG_SOURCE_PROTO:=git
PKG_SOURCE_URL:=https://github.com/derpyspike/dongie-ims.git
PKG_SOURCE_VERSION:=feat/openwrt-luci
PKG_MIRROR_HASH:=skip

PKG_MAINTAINER:=Alejandro Martinez <zen@itram.es>
PKG_LICENSE:=GPL-3.0-only
PKG_LICENSE_FILES:=LICENSE

PKG_BUILD_DEPENDS:=golang/host patch/host
PKG_BUILD_PARALLEL:=1
PKG_BUILD_FLAGS:=no-mips16

GO_PKG:=dongie-ims

include $(INCLUDE_DIR)/package.mk
include $(TOPDIR)/feeds/packages/lang/golang/golang-package.mk

define Package/dongie-ims
  SECTION:=net
  CATEGORY:=Network
  SUBMENU:=Telephony
  TITLE:=Userspace VoWiFi/VoLTE IMS daemon for MSM8916 sticks
  URL:=https://github.com/derpyspike/dongie-ims
  DEPENDS:=@TARGET_msm89xx $(GO_ARCH_DEPENDS) +modemmanager +qmi-utils +ip-full +ca-bundle
endef

define Package/dongie-ims/description
 Userspace IMS daemon (VoWiFi over IKEv2/SWu and VoLTE over the DATA6_CNTL
 QMI channel / wwan1) built on github.com/damonto/ims-go. Keeps a SIM
 registered for calls and SMS on MSM8916 sticks whose modem firmware lacks
 native VoLTE support, exposes a unix-socket JSON API, and serves the phone
 UI through a small authenticated CGI shim.
endef

define Package/dongie-ims/conffiles
/etc/config/dongie-ims
/etc/dongie-ims/
endef

define Build/Compile
	cd $(PKG_BUILD_DIR) && \
		$(GO_PKG_VARS) sh ./scripts/vendor.sh
	cd $(PKG_BUILD_DIR) && \
		$(GO_PKG_VARS) CGO_ENABLED=0 \
		go build -mod=vendor -trimpath \
			-ldflags="-s -w -X main.version=$(PKG_VERSION)" \
			-o $(PKG_BUILD_DIR)/dongie-ims .
	cd $(PKG_BUILD_DIR)/openwrt/dongie-cgi && \
		$(GO_PKG_VARS) CGO_ENABLED=0 \
		go build -trimpath -ldflags="-s -w" \
			-o $(PKG_BUILD_DIR)/dongie-cgi .
endef

define Package/dongie-ims/install
	$(INSTALL_DIR) $(1)/usr/bin $(1)/www/cgi-bin
	$(INSTALL_DIR) $(1)/etc/init.d $(1)/etc/config $(1)/etc/dongie-ims
	$(INSTALL_BIN) $(PKG_BUILD_DIR)/dongie-ims $(1)/usr/bin/dongie-ims
	$(INSTALL_BIN) $(PKG_BUILD_DIR)/dongie-cgi $(1)/www/cgi-bin/dongie
	$(INSTALL_BIN) ./files/dongie-ims.init $(1)/etc/init.d/dongie-ims
	$(INSTALL_CONF) ./files/dongie-ims.config $(1)/etc/config/dongie-ims
endef

$(eval $(call BuildPackage,dongie-ims))
