// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

import {FixtureToken} from "./FixtureToken.sol";

/// @notice Test fixture: no sell fee at launch, but the owner can raise it to 100%.
contract FeeSwitchToken is FixtureToken {
    uint256 public sellFee;

    constructor(address factory, address wrapped) FixtureToken("Fee Switch Token", "SWITCH", factory, wrapped) {}

    function setSellFee(uint256 pct) external onlyOwner {
        require(pct <= 100, "fee above 100%");
        sellFee = pct;
    }

    function _move(address from, address to, uint256 value) internal override {
        uint256 fee = _isSell(from, to) ? (value * sellFee) / 100 : 0;
        if (fee > 0) _send(from, owner, fee);
        _send(from, to, value - fee);
    }
}
