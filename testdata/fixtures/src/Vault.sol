// SPDX-License-Identifier: MIT
pragma solidity 0.8.28;

/// @notice Test fixture for the contract panel: payable, owner-only, tuple, array and custom-error
/// functions, so every form field and decoder has something to chew on. Local forks only.
contract Vault {
    struct Config {
        address keeper;
        uint24 fee;
        bool open;
    }

    address public owner;
    Config public config;
    uint256[] public limits;
    mapping(address => uint256) public deposits;

    event Deposited(address indexed who, uint256 amount);
    event Withdrawn(address indexed who, uint256 amount);
    event Configured(address indexed keeper, uint24 fee, bool open);

    error NotOwner(address caller);
    error TooMuch(uint256 asked, uint256 available);

    constructor() {
        owner = msg.sender;
        config = Config(msg.sender, 30, true);
    }

    function initialize(address owner_) external {
        require(owner == address(0), "already initialized");
        owner = owner_;
        config = Config(owner_, 30, true);
    }

    function deposit() external payable {
        require(config.open, "vault closed");
        deposits[msg.sender] += msg.value;
        emit Deposited(msg.sender, msg.value);
    }

    function withdraw(uint256 amount) external {
        uint256 have = deposits[msg.sender];
        if (amount > have) revert TooMuch(amount, have);
        deposits[msg.sender] = have - amount;
        payable(msg.sender).transfer(amount);
        emit Withdrawn(msg.sender, amount);
    }

    function configure(Config calldata next) external {
        if (msg.sender != owner) revert NotOwner(msg.sender);
        config = next;
        emit Configured(next.keeper, next.fee, next.open);
    }

    function setLimits(uint256[] calldata next) external {
        if (msg.sender != owner) revert NotOwner(msg.sender);
        limits = next;
    }

    function getConfig() external view returns (Config memory) {
        return config;
    }

    function limitCount() external view returns (uint256) {
        return limits.length;
    }

    function divide(uint256 a, uint256 b) external pure returns (uint256) {
        return a / b;
    }
}
